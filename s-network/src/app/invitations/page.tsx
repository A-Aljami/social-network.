"use client";

import React, { useState, useEffect } from "react";
import { useRouter } from "next/navigation";
import { Loader2, CheckCircle, XCircle, Bell } from "lucide-react";
import Link from "next/link";

interface Invitation {
  id: number;
  group_id: number;
  user_id: number;
  inviter_id: number;
  invited_at: string;
  status: string;
  group_name: string;
  inviter_name: string;
}

export default function Invitations() {
  const router = useRouter();
  const [invitations, setInvitations] = useState<Invitation[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);

  useEffect(() => {
    fetchInvitations();
  }, []);

  const fetchInvitations = async () => {
    try {
      const response = await fetch("http://localhost:8080/api/user/invitations", {
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`HTTP error! Status: ${response.status}`);
      }
      
      const data = await response.json();
      // Ensure invitations is always an array
      setInvitations(Array.isArray(data) ? data : []);
      setIsLoading(false);
    } catch (err) {
      console.error("Failed to fetch invitations:", err);
      setError("Failed to load invitations. Please try again later.");
      setIsLoading(false);
    }
  };

  const handleInvitationResponse = async (invitationId: number, status: 'accept' | 'decline') => {
    try {
      setIsLoading(true);
      setError(null);
      
      const response = await fetch(`http://localhost:8080/api/invitations/${invitationId}/${status}`, {
        method: "POST",
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`HTTP error! Status: ${response.status}`);
      }
      
      const data = await response.json();
      
      // Remove the responded invitation from the list
      setInvitations(prev => prev.filter(inv => inv.id !== invitationId));
      
      // Show success message
      setSuccessMessage(
        status === 'accept' 
          ? "You have successfully joined the group!" 
          : "Invitation declined."
      );
      
      // Clear success message after a delay
      setTimeout(() => {
        setSuccessMessage(null);
      }, 3000);
      
      setIsLoading(false);
    } catch (err) {
      console.error(`Failed to ${status} invitation:`, err);
      setError(`Failed to ${status} invitation. Please try again.`);
      setIsLoading(false);
    }
  };

  if (isLoading && invitations.length === 0) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <Loader2 className="h-8 w-8 animate-spin text-gray-500" />
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-gray-50">
      <div className="max-w-4xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
        <div className="bg-white rounded-lg shadow-sm p-6 mb-8">
          <div className="flex items-center mb-4">
            <Bell className="h-6 w-6 text-indigo-600 mr-2" />
            <h1 className="text-2xl font-bold text-gray-900">Group Invitations</h1>
          </div>
          
          <p className="text-gray-600 mb-4">
            Review and respond to your group invitations
          </p>
          
          {error && (
            <div className="bg-red-100 border border-red-400 text-red-700 px-4 py-3 rounded relative mb-4">
              {error}
            </div>
          )}
          
          {successMessage && (
            <div className="bg-green-100 border border-green-400 text-green-700 px-4 py-3 rounded relative mb-4">
              {successMessage}
            </div>
          )}
          
          {invitations.length === 0 ? (
            <div className="text-center py-12 border rounded-lg bg-gray-50">
              <p className="text-gray-500 mb-4">You don't have any pending invitations</p>
              <Link
                href="/group"
                className="inline-flex items-center px-4 py-2 bg-indigo-600 text-white rounded-md hover:bg-indigo-700"
              >
                Browse Groups
              </Link>
            </div>
          ) : (
            <div className="divide-y">
              {invitations.map((invitation) => (
                <div key={invitation.id} className="py-6">
                  <div className="flex flex-col md:flex-row md:items-center md:justify-between">
                    <div className="mb-4 md:mb-0">
                      <h3 className="text-lg font-medium text-gray-900 mb-1">
                        {invitation.group_name}
                      </h3>
                      <p className="text-gray-600 text-sm">
                        Invited by {invitation.inviter_name} on {new Date(invitation.invited_at).toLocaleDateString()}
                      </p>
                    </div>
                    
                    <div className="flex space-x-3">
                      <button
                        onClick={() => handleInvitationResponse(invitation.id, 'accept')}
                        className="inline-flex items-center px-4 py-2 bg-green-600 text-white rounded-md hover:bg-green-700"
                        disabled={isLoading}
                      >
                        <CheckCircle className="h-5 w-5 mr-1" />
                        Accept
                      </button>
                      
                      <button
                        onClick={() => handleInvitationResponse(invitation.id, 'decline')}
                        className="inline-flex items-center px-4 py-2 bg-red-600 text-white rounded-md hover:bg-red-700"
                        disabled={isLoading}
                      >
                        <XCircle className="h-5 w-5 mr-1" />
                        Decline
                      </button>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="text-center">
          <Link
            href="/group"
            className="inline-flex items-center px-4 py-2 bg-gray-200 text-gray-800 rounded-md hover:bg-gray-300"
          >
            Back to Groups
          </Link>
        </div>
      </div>
    </div>
  );
} 