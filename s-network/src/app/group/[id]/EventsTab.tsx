import React, { useState, useEffect, useRef, useCallback } from 'react';
import { CalendarDays, Clock, User, Plus, Trash2, Check, X, Loader2, Users, ChevronDown, ChevronUp, Bell } from '../../components/icons';
import DatePicker from 'react-datepicker';
import 'react-datepicker/dist/react-datepicker.css';

interface Event {
  id: number;
  group_id: number;
  creator_id: number;
  title: string;
  description: string;
  event_time: string;
  created_at: string;
  creator_name: string;
  going_count: number;
  not_going_count: number;
  user_response: string; // 'going', 'not_going', or ''
}

interface EventResponse {
  id: number;
  event_id: number;
  user_id: number;
  response: string;
  created_at: string;
  username: string;
}

interface EventsTabProps {
  groupId: number;
  isAdmin: boolean;
  isMember: boolean;
  userId: number | null;
}

const EventsTab: React.FC<EventsTabProps> = ({ groupId, isAdmin, isMember, userId }) => {
  const [events, setEvents] = useState<Event[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [expandedEventId, setExpandedEventId] = useState<number | null>(null);
  const [eventDetails, setEventDetails] = useState<{
    event: Event;
    going_attendees: EventResponse[];
    notgoing_attendees: EventResponse[];
  } | null>(null);
  const [isLoadingDetails, setIsLoadingDetails] = useState(false);
  
  // WebSocket reference
  const wsRef = useRef<WebSocket | null>(null);
  const [wsConnected, setWsConnected] = useState(false);
  const reconnectTimeoutRef = useRef<NodeJS.Timeout | null>(null);

  // Create event form state
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [eventDate, setEventDate] = useState<Date | null>(new Date());
  const [eventTime, setEventTime] = useState<Date | null>(new Date());
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [eventActionLoading, setEventActionLoading] = useState<number | null>(null);
  
  // Track component visibility
  const [isVisible, setIsVisible] = useState(true);
  const componentRef = useRef<HTMLDivElement>(null);

  // Reference to track the last fetch time to avoid overlapping requests
  const lastFetchTimeRef = useRef<number>(0);
  
  // Memoize the fetchEvents function to avoid recreating it on each render
  const fetchEvents = useCallback(async (isAutoRefresh = false) => {
    // Prevent multiple fetches within a short time period
    const now = Date.now();
    if (isAutoRefresh && now - lastFetchTimeRef.current < 5000) {
      console.log('Skipping event fetch - too soon since last fetch');
      return;
    }
    
    lastFetchTimeRef.current = now;
    
    try {
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      console.log(`Fetching events from: ${backendUrl}/api/group/${groupId}/events`);
      
      // Only show loading indicator for initial load, not for refreshes
      if (events.length === 0) {
        setIsLoading(true);
      }
      
      const response = await fetch(`${backendUrl}/api/group/${groupId}/events`, {
        credentials: 'include',
      });

      if (!response.ok) {
        const errorText = await response.text();
        console.error('Error response:', {
          status: response.status,
          statusText: response.statusText,
          headers: Object.fromEntries([...response.headers.entries()]),
          body: errorText
        });
        throw new Error(`HTTP error! Status: ${response.status}, Body: ${errorText}`);
      }

      const data = await response.json();
      console.log('Events data:', data);
      
      // Update events with new data
      setEvents(Array.isArray(data) ? data : []);
      
    } catch (error) {
      console.error('Failed to fetch events:', error);
      // Only show error for manual refreshes, not auto-refreshes
      if (!isAutoRefresh) {
        setError(`Failed to load events: ${error.message}`);
      }
      // Don't change events array on error for auto-refreshes
      if (events.length === 0) {
        setEvents([]);
      }
    } finally {
      setIsLoading(false);
    }
  }, [events, groupId]);


  // WebSocket heartbeat to keep the connection alive
  useEffect(() => {
    if (wsRef.current && wsConnected) {
      const heartbeatInterval = setInterval(() => {
        if (wsRef.current?.readyState === WebSocket.OPEN) {
          console.log('Sending heartbeat ping');
          wsRef.current.send(JSON.stringify({ type: 'ping' }));
        }
      }, 15000); // Send heartbeat every 15 seconds
      
      return () => clearInterval(heartbeatInterval);
    }
  }, [wsConnected]);

  // Auto-refresh events every 30 seconds
  useEffect(() => {
    if (isMember) {
      // Set up a polling interval for events
      const eventCheckInterval = setInterval(() => {
        // Check for new events every 30 seconds
        console.log("Auto-checking for new events");
        fetchEvents(true); // true flag indicates this is an auto-refresh
      }, 3000); // Check every 30 seconds
      
      return () => {
        clearInterval(eventCheckInterval);
      };
    }
  }, [isMember, fetchEvents]);

  // Handle WebSocket events
  const handleNewEventWs = (data: any) => {
    if (!data.event) return;
    
    // Immediately add new event without waiting for refresh
    const newEvent = {
      ...data.event,
      user_response: '',  // Initialize with empty response for new events
      going_count: data.event.going_count || 0,
      not_going_count: data.event.not_going_count || 0
    };
    
    // Check if this event already exists
    setEvents(prevEvents => {
      const exists = prevEvents.some(event => event.id === data.event.id);
      if (exists) return prevEvents;
      
      // Add the new event to the top of the list
      return [newEvent, ...prevEvents];
    });
  };
  
  const handleEventResponseWs = (data: any) => {
    if (!data.event_id) return;
    
    setEvents(prevEvents => 
      prevEvents.map(event => 
        event.id === data.event_id
          ? {
              ...event,
              going_count: data.event?.going_count !== undefined ? data.event.going_count : event.going_count,
              not_going_count: data.event?.not_going_count !== undefined ? data.event.not_going_count : event.not_going_count,
              // Update user_response if it's the current user
              user_response: data.user_id === userId ? data.response : event.user_response
            }
          : event
      )
    );
    
    // Update event details if currently viewing this event
    if (expandedEventId === data.event_id && eventDetails) {
      fetchEventDetails(data.event_id);
    }
  };
  
  const handleEventDeleted = (data: any) => {
    if (!data.event_id) return;
    
    setEvents(prevEvents => prevEvents.filter(event => event.id !== data.event_id));
    
    // Reset expanded event if it was the deleted one
    if (expandedEventId === data.event_id) {
      setExpandedEventId(null);
      setEventDetails(null);
    }
  };

  // Setup WebSocket connection
  useEffect(() => {
    if (isMember && userId) {
      // Immediately fetch events when component mounts
      fetchEvents();      
      const setupWebSocket = () => {
        const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
        const wsUrl = backendUrl.replace(/^http/, 'ws');
        
        // Include user_id directly in the WebSocket URL for authentication
        const socket = new WebSocket(`${wsUrl}/api/group/${groupId}/events/ws?user_id=${userId}`);
        
        socket.onopen = () => {
          console.log('WebSocket connection established for events');
          setWsConnected(true);
          
          // If we had a reconnect timeout, clear it
          if (reconnectTimeoutRef.current) {
            clearTimeout(reconnectTimeoutRef.current);
            reconnectTimeoutRef.current = null;
          }
          
          // Initial message to associate this connection with the group and user
          socket.send(JSON.stringify({
            type: 'initialize',
            user_id: userId,
            group_id: groupId
          }));
        };
        
        socket.onmessage = (event) => {
          try {
            const data = JSON.parse(event.data);
            console.log('WebSocket message received:', data);
            
            switch (data.type) {
              case 'new_event':
                handleNewEventWs(data);
                break;
              case 'event_response':
                handleEventResponseWs(data);
                break;
              case 'event_deleted':
                handleEventDeleted(data);
                break;
              case 'ping':
                // Respond with pong to keep connection alive
                socket.send(JSON.stringify({ type: 'pong' }));
                break;
              default:
                console.log('Unknown message type:', data.type);
            }
          } catch (error) {
            console.error('Error parsing WebSocket message:', error);
          }
        };
        
        socket.onclose = (event) => {
          console.log('WebSocket connection closed', event);
          setWsConnected(false);
          
          // Attempt to reconnect with exponential backoff
          if (!event.wasClean) {
            const reconnectDelay = Math.min(30000, (reconnectTimeoutRef.current ? 50 : 10) * 1.5);
            console.log(`Attempting to reconnect in ${reconnectDelay/1000} seconds`);
            
            reconnectTimeoutRef.current = setTimeout(() => {
              if (wsRef.current?.readyState !== WebSocket.OPEN) {
                setupWebSocket();
              }
            }, reconnectDelay);
          }
        };
        
        socket.onerror = (error) => {
          console.error('WebSocket error:', error);
        };
        
        wsRef.current = socket;
      };
      
      setupWebSocket();
      
      // Cleanup on unmount
      return () => {
        if (wsRef.current?.readyState === WebSocket.OPEN) {
          wsRef.current.close();
        }
        
        if (reconnectTimeoutRef.current) {
          clearTimeout(reconnectTimeoutRef.current);
        }
      };
    }
  }, [groupId, isMember, userId, fetchEvents]);

  // Fetch event details
  const fetchEventDetails = async (eventId: number) => {
    if (expandedEventId === eventId) {
      setExpandedEventId(null);
      setEventDetails(null);
      return;
    }

    try {
      setIsLoadingDetails(true);
      setExpandedEventId(eventId);
      
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const url = `${backendUrl}/api/group/events/${eventId}`;
      
      console.log(`Fetching event details for event ${eventId}:`, { url });
      
      const response = await fetch(url, {
        credentials: 'include',
      });

      if (!response.ok) {
        const errorText = await response.text();
        console.error('Error fetching event details:', {
          status: response.status,
          statusText: response.statusText,
          headers: Object.fromEntries([...response.headers.entries()]),
          body: errorText
        });
        throw new Error(`Server error: ${response.status} - ${errorText || response.statusText}`);
      }

      const data = await response.json();
      console.log('Event details data:', data);
      setEventDetails(data);
    } catch (error) {
      console.error('Failed to fetch event details:', error);
      setError(`Failed to load event details: ${error.message}`);
      setExpandedEventId(null);
    } finally {
      setIsLoadingDetails(false);
    }
  };

  // Handle event response (going/not going)
  const handleEventResponse = async (eventId: number, response: 'going' | 'not_going') => {
    try {
      setEventActionLoading(eventId);
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const url = `${backendUrl}/api/group/events/${eventId}/respond`;
      const payload = { response };
      
      console.log(`Responding to event ${eventId} with ${response}:`, { url, payload });
      
      const result = await fetch(url, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        credentials: 'include',
        body: JSON.stringify(payload),
      });

      if (!result.ok) {
        const errorText = await result.text();
        console.error('Error responding to event:', {
          status: result.status,
          statusText: result.statusText,
          headers: Object.fromEntries([...result.headers.entries()]),
          body: errorText
        });
        throw new Error(`Server error: ${result.status} - ${errorText || result.statusText}`);
      }

      let responseData;
      try {
        responseData = await result.json();
      } catch (e) {
        console.log('Response was not JSON, using calculated counts');
        responseData = {};
      }
      
      // Show success message
      setError(`Successfully marked as ${response === 'going' ? 'going' : 'not going'}`);
      setTimeout(() => setError(null), 300);
      
      // Update the local events state with the server response data
      setEvents(prevEvents =>
        prevEvents.map(event =>
          event.id === eventId
            ? {
                ...event,
                user_response: response,
                going_count: responseData.going_count !== undefined ? responseData.going_count : (
                  response === 'going'
                    ? event.user_response === 'going'
                      ? event.going_count
                      : event.user_response === 'not_going'
                      ? event.going_count + 1
                      : event.going_count + 1
                    : event.user_response === 'going'
                    ? event.going_count - 1
                    : event.going_count
                ),
                not_going_count: responseData.not_going_count !== undefined ? responseData.not_going_count : (
                  response === 'not_going'
                    ? event.user_response === 'not_going'
                      ? event.not_going_count
                      : event.user_response === 'going'
                      ? event.not_going_count + 1
                      : event.not_going_count + 1
                    : event.user_response === 'not_going'
                    ? event.not_going_count - 1
                    : event.not_going_count
                ),
              }
            : event
        )
      );

      // If we have expanded event details, refresh them
      if (expandedEventId === eventId) {
        fetchEventDetails(eventId);
      }
    } catch (error) {
      console.error('Failed to respond to event:', error);
      setError(`Failed to save your response: ${error.message}`);
    } finally {
      setEventActionLoading(null);
    }
  };

  // Handle create event form submission
  const handleCreateEvent = async (e: React.FormEvent) => {
    e.preventDefault();
    
    if (!title || !description || !eventDate || !eventTime) {
      setError('Please fill in all fields');
      return;
    }
    
    try {
      setIsSubmitting(true);
      
      // Combine date and time for event_time
      const combinedDateTime = new Date(
        eventDate.getFullYear(),
        eventDate.getMonth(),
        eventDate.getDate(),
        eventTime.getHours(),
        eventTime.getMinutes()
      );
      
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const url = `${backendUrl}/api/group/${groupId}/events`;
      const payload = {
        title,
        description,
        event_time: combinedDateTime.toISOString(),
      };
      
      console.log('Creating event:', { url, payload });
      
      const response = await fetch(url, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        credentials: 'include',
        body: JSON.stringify(payload),
      });
      
      if (!response.ok) {
        const errorText = await response.text();
        console.error('Error creating event:', {
          status: response.status,
          statusText: response.statusText,
          headers: Object.fromEntries([...response.headers.entries()]),
          body: errorText
        });
        throw new Error(`Server error: ${response.status} - ${errorText || response.statusText}`);
      }
      
      const result = await response.json();
      console.log('Event created successfully:', result);
      
      // Reset form
      setTitle('');
      setDescription('');
      setEventDate(new Date());
      setEventTime(new Date());
      setShowCreateModal(false);
      
      // Show success message
      setError('Event created successfully!');
      setTimeout(() => setError(null), 300);
      
      // Refresh events
      fetchEvents();
    } catch (error) {
      console.error('Failed to create event:', error);
      setError(`Failed to create event: ${error.message}`);
    } finally {
      setIsSubmitting(false);
    }
  };

  // Handle delete event
  const handleDeleteEvent = async (eventId: number) => {
    if (!confirm('Are you sure you want to delete this event?')) {
      return;
    }
    
    try {
      setEventActionLoading(eventId);
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      const url = `${backendUrl}/api/group/events/${eventId}`;
      
      console.log(`Deleting event ${eventId}:`, { url });
      
      const response = await fetch(url, {
        method: 'DELETE',
        credentials: 'include',
      });
      
      if (!response.ok) {
        const errorText = await response.text();
        console.error('Error deleting event:', {
          status: response.status,
          statusText: response.statusText,
          headers: Object.fromEntries([...response.headers.entries()]),
          body: errorText
        });
        throw new Error(`Server error: ${response.status} - ${errorText || response.statusText}`);
      }
      
      // Show success message
      setError('Event deleted successfully!');
      setTimeout(() => setError(null), 300);
      
      // Remove event from list
      setEvents(events.filter(event => event.id !== eventId));
      
      // Reset expanded event if it was the deleted one
      if (expandedEventId === eventId) {
        setExpandedEventId(null);
        setEventDetails(null);
      }
    } catch (error) {
      console.error('Failed to delete event:', error);
      setError(`Failed to delete event: ${error.message}`);
    } finally {
      setEventActionLoading(null);
    }
  };

  // Format date for display
  const formatDate = (dateString: string) => {
    const date = new Date(dateString);
    return date.toLocaleDateString('en-US', {
      weekday: 'long',
      year: 'numeric',
      month: 'long',
      day: 'numeric',
    });
  };

  // Format time for display
  const formatTime = (dateString: string) => {
    const date = new Date(dateString);
    return date.toLocaleTimeString('en-US', {
      hour: '2-digit',
      minute: '2-digit',
    });
  };

  if (!isMember) {
    return (
      <div className="text-center py-12 bg-gray-50 rounded-lg">
        <h3 className="text-lg font-medium text-gray-500">
          You need to be a member to view events
        </h3>
      </div>
    );
  }

  return (
    <div ref={componentRef}>
      <div className="flex items-center justify-between mb-6">
        <div className="flex items-center">
          <CalendarDays className="h-6 w-6 text-gray-500 mr-2" />
          <h2 className="text-xl font-semibold text-gray-900">Events</h2>
          {wsConnected && (
            <div className="ml-2 bg-green-500 text-white text-xs font-bold px-2 py-1 rounded-full">
              Live
            </div>
          )}
        </div>
        
        <button
          onClick={() => setShowCreateModal(true)}
          className="inline-flex items-center px-4 py-2 bg-indigo-600 text-white rounded-md hover:bg-indigo-700"
        >
          <Plus className="h-5 w-5 mr-2" />
          Create Event
        </button>
      </div>

      {error && (
        <div className="bg-red-100 border border-red-400 text-red-700 px-4 py-3 rounded relative mb-6">
          {error}
          <button
            onClick={() => setError(null)}
            className="absolute top-0 bottom-0 right-0 px-4 py-3"
          >
            <X className="h-5 w-5" />
          </button>
        </div>
      )}

      {isLoading ? (
        <div className="flex justify-center py-12">
          <Loader2 className="h-8 w-8 animate-spin text-gray-500" />
        </div>
      ) : events.length === 0 ? (
        <div className="text-center py-12 bg-gray-50 rounded-lg">
          <h3 className="text-lg font-medium text-gray-500">No events scheduled</h3>
          <p className="text-gray-400 mt-2">Create a new event for this group</p>
        </div>
      ) : (
        <div className="space-y-6">
          {events.map((event) => (
            <div
              key={event.id}
              className="bg-white border rounded-lg overflow-hidden shadow-sm"
            >
              <div className="p-6">
                <div className="flex justify-between items-start">
                  <h3 className="text-xl font-bold text-gray-900">{event.title}</h3>
                  
                  {(isAdmin || userId === event.creator_id) && (
                    <button
                      onClick={() => handleDeleteEvent(event.id)}
                      disabled={eventActionLoading === event.id}
                      className="text-gray-400 hover:text-red-500"
                    >
                      {eventActionLoading === event.id ? (
                        <Loader2 className="h-5 w-5 animate-spin" />
                      ) : (
                        <Trash2 className="h-5 w-5" />
                      )}
                    </button>
                  )}
                </div>
                
                <div className="mt-2 text-gray-600">{event.description}</div>
                
                <div className="mt-4 flex flex-col sm:flex-row sm:items-center gap-4">
                  <div className="flex items-center text-sm text-gray-500">
                    <CalendarDays className="h-5 w-5 mr-1.5 text-gray-400" />
                    {formatDate(event.event_time)}
                  </div>
                  
                  <div className="flex items-center text-sm text-gray-500">
                    <Clock className="h-5 w-5 mr-1.5 text-gray-400" />
                    {formatTime(event.event_time)}
                  </div>
                  
                  <div className="flex items-center text-sm text-gray-500">
                    <User className="h-5 w-5 mr-1.5 text-gray-400" />
                    Created by {event.creator_name}
                  </div>
                </div>
                
                <div className="mt-6 border-t pt-4">
                  <div className="flex items-center justify-between">
                    <div className="flex flex-col sm:flex-row sm:gap-4">
                      <div className="text-sm text-gray-600">
                        <span className="font-medium text-green-600">{event.going_count}</span> going
                      </div>
                      <div className="text-sm text-gray-600">
                        <span className="font-medium text-red-600">{event.not_going_count}</span> not going
                      </div>
                    </div>
                    
                    <div className="flex gap-2">
                      <button
                        onClick={() => handleEventResponse(event.id, 'going')}
                        disabled={eventActionLoading === event.id}
                        className={`px-3 py-1.5 text-sm rounded-md flex items-center ${
                          event.user_response === 'going'
                            ? 'bg-green-100 text-green-700 border border-green-300'
                            : 'bg-gray-100 text-gray-700 border border-gray-300 hover:bg-gray-200'
                        }`}
                      >
                        {eventActionLoading === event.id ? (
                          <Loader2 className="h-4 w-4 animate-spin mr-1.5" />
                        ) : (
                          <Check className="h-4 w-4 mr-1.5" />
                        )}
                        Going
                      </button>
                      
                      <button
                        onClick={() => handleEventResponse(event.id, 'not_going')}
                        disabled={eventActionLoading === event.id}
                        className={`px-3 py-1.5 text-sm rounded-md flex items-center ${
                          event.user_response === 'not_going'
                            ? 'bg-red-100 text-red-700 border border-red-300'
                            : 'bg-gray-100 text-gray-700 border border-gray-300 hover:bg-gray-200'
                        }`}
                      >
                        {eventActionLoading === event.id ? (
                          <Loader2 className="h-4 w-4 animate-spin mr-1.5" />
                        ) : (
                          <X className="h-4 w-4 mr-1.5" />
                        )}
                        Not Going
                      </button>
                    </div>
                  </div>
                  
                  <div className="mt-4 text-center">
                    <button
                      onClick={() => fetchEventDetails(event.id)}
                      className="text-indigo-600 font-medium flex items-center mx-auto hover:text-indigo-700"
                    >
                      {expandedEventId === event.id ? (
                        <>
                          <ChevronUp className="h-4 w-4 mr-1" />
                          Hide details
                        </>
                      ) : (
                        <>
                          <ChevronDown className="h-4 w-4 mr-1" />
                          Show attendees
                        </>
                      )}
                    </button>
                  </div>
                  
                  {expandedEventId === event.id && (
                    <div className="mt-4 pt-4 border-t">
                      {isLoadingDetails ? (
                        <div className="text-center py-4">
                          <Loader2 className="h-6 w-6 animate-spin mx-auto text-gray-400" />
                        </div>
                      ) : eventDetails ? (
                        <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
                          <div>
                            <h4 className="text-sm font-medium text-gray-900 mb-2 flex items-center">
                              <Check className="h-4 w-4 text-green-600 mr-1.5" /> 
                              Going ({eventDetails.going_attendees?.length || 0})
                            </h4>
                            <ul className="space-y-1">
                              {!eventDetails.going_attendees || eventDetails.going_attendees.length === 0 ? (
                                <li className="text-sm text-gray-500 italic">No one has confirmed yet</li>
                              ) : (
                                eventDetails.going_attendees.map(attendee => (
                                  <li key={attendee.id} className="text-sm">
                                    <span className="text-gray-700">{attendee.username}</span>
                                  </li>
                                ))
                              )}
                            </ul>
                          </div>
                          
                          <div>
                            <h4 className="text-sm font-medium text-gray-900 mb-2 flex items-center">
                              <X className="h-4 w-4 text-red-600 mr-1.5" /> 
                              Not Going ({eventDetails.notgoing_attendees?.length || 0})
                            </h4>
                            <ul className="space-y-1">
                              {!eventDetails.notgoing_attendees || eventDetails.notgoing_attendees.length === 0 ? (
                                <li className="text-sm text-gray-500 italic">No one has declined yet</li>
                              ) : (
                                eventDetails.notgoing_attendees.map(attendee => (
                                  <li key={attendee.id} className="text-sm">
                                    <span className="text-gray-700">{attendee.username}</span>
                                  </li>
                                ))
                              )}
                            </ul>
                          </div>
                        </div>
                      ) : null}
                    </div>
                  )}
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Create Event Modal */}
      {showCreateModal && (
        <div className="fixed inset-0 bg-gray-600 bg-opacity-50 overflow-y-auto h-full w-full flex items-center justify-center z-50">
          <div className="relative bg-white rounded-lg shadow-xl max-w-lg mx-auto p-6 w-full">
            <h2 className="text-2xl font-bold mb-4">Create New Event</h2>
            
            <form onSubmit={handleCreateEvent}>
              <div className="mb-4">
                <label htmlFor="title" className="block text-sm font-medium text-gray-700 mb-1">
                  Event Title
                </label>
                <input
                  type="text"
                  id="title"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  className="w-full px-3 py-2 border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-indigo-500"
                  placeholder="Enter event title"
                  required
                  autoFocus
                />
              </div>
              
              <div className="mb-4">
                <label htmlFor="description" className="block text-sm font-medium text-gray-700 mb-1">
                  Description
                </label>
                <textarea
                  id="description"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  rows={3}
                  className="w-full px-3 py-2 border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-indigo-500"
                  placeholder="Enter event description"
                  required
                />
              </div>
              
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 mb-6">
                <div>
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Date
                  </label>
                  <DatePicker
                    selected={eventDate}
                    onChange={(date: Date | null) => setEventDate(date)}
                    minDate={new Date()}
                    className="w-full px-3 py-2 border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-indigo-500"
                    required
                  />
                </div>
                
                <div>
                  <label className="block text-sm font-medium text-gray-700 mb-1">
                    Time
                  </label>
                  <DatePicker
                    selected={eventTime}
                    onChange={(date: Date | null) => setEventTime(date)}
                    showTimeSelect
                    showTimeSelectOnly
                    timeIntervals={15}
                    timeCaption="Time"
                    dateFormat="h:mm aa"
                    className="w-full px-3 py-2 border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-indigo-500"
                    required
                  />
                </div>
              </div>
              
              <div className="flex justify-end space-x-3">
                <button
                  type="button"
                  onClick={() => setShowCreateModal(false)}
                  className="px-4 py-2 border border-gray-300 rounded-md text-gray-700 hover:bg-gray-50"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={isSubmitting}
                  className="px-4 py-2 bg-indigo-600 text-white rounded-md hover:bg-indigo-700 focus:outline-none focus:ring-2 focus:ring-indigo-500 disabled:bg-indigo-400"
                >
                  {isSubmitting ? (
                    <span className="flex items-center">
                      <Loader2 className="animate-spin h-4 w-4 mr-2" />
                      Creating...
                    </span>
                  ) : (
                    "Create Event"
                  )}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
};

export default EventsTab; 